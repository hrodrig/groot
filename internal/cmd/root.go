package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/hrodrig/groot/internal/collector"
	"github.com/hrodrig/groot/internal/config"
	"github.com/hrodrig/groot/internal/kubeloader"
	"github.com/hrodrig/groot/internal/logx"
	"github.com/hrodrig/groot/internal/notifier"
	"github.com/hrodrig/groot/internal/uploader"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	cfgFile            string
	printSampleConfig  bool
	verbose            bool
	quiet              bool
	noNotify           bool
	noUpload           bool
	noColor            bool
	message            string
	kubeconfigOverride string
	buildVersion       = "dev"
	buildCommit        = "unknown"
	buildBranch        = "unknown"
	buildDate          = "unknown"
	testConnection     bool
	collectLogsSince   string
	listJobs           bool
	summaryFlag        bool // ROADMAP #42 — print human-readable summary footer
	collectOutputForm  string
	strictMode         bool // ROADMAP #82 — exit 5 on partial failures
	strictThreshold    = 1
)

var rootCmd = &cobra.Command{
	Use:   "groot",
	Short: "Collect Kubernetes logs and cluster context",
	Long:  "Groot collects read-only Kubernetes logs, events, and selected API snapshots into one archive (client-go; no kubectl binary required).",
	// Match kzero: cobra must not dump Usage/Error when PersistentPreRunE returns
	// ErrVersionPrinted (empty Error() string) or other handled sentinels; main prints real errors.
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		if printSampleConfig {
			// Write to stdout so shell redirects (`> file`) work. Cobra's cmd.Print uses stderr.
			_, err := fmt.Fprint(cmd.OutOrStdout(), config.SampleYAML())
			return err
		}
		if testConnection {
			cfg, err := config.Load(cfgFile)
			if err != nil {
				return NewExitError(ExitConfigError, fmt.Errorf("load config: %w", err))
			}
			applyKubeconfigFlag(&cfg)
			meta, err := runConnectionTest(cmd.Context(), cfg)
			if err != nil {
				// runConnectionTest wraps kubernetes.NewForConfig / list-namespaces;
				// surface it as Kubernetes code so scripts can react differently.
				return NewExitError(ExitKubernetesError, err)
			}
			if !quiet {
				fmt.Fprintf(
					cmd.OutOrStdout(),
					"Kubernetes connection: OK (context=%s cluster=%s server=%s)\n",
					meta.Context,
					meta.Cluster,
					meta.Server,
				)
			}
			return nil
		}
		return cmd.Help()
	},
}

var collectCmd = &cobra.Command{
	Use:   "collect",
	Short: "Collect cluster logs",
	RunE: func(cmd *cobra.Command, _ []string) error {
		logger := logx.New(verbose, quiet, noColor)

		if printSampleConfig {
			// Write to stdout so shell redirects (`> file`) work. Cobra's cmd.Print uses stderr.
			_, err := fmt.Fprint(cmd.OutOrStdout(), config.SampleYAML())
			return err
		}

		cfg, err := config.Load(cfgFile)
		if err != nil {
			return NewExitError(ExitConfigError, fmt.Errorf("load config: %w", err))
		}
		if cmd.Flags().Lookup("since").Changed {
			norm, normErr := config.NormalizePodLogsSince(collectLogsSince)
			if normErr != nil {
				return NewExitError(ExitConfigError, fmt.Errorf("invalid --since: %w", normErr))
			}
			cfg.Collection.PodLogsSince = norm
		}
		applyKubeconfigFlag(&cfg)
		if testConnection {
			meta, err := runConnectionTest(cmd.Context(), cfg)
			if err != nil {
				logger.Error("kubernetes connection test failed: %v", err)
				return NewExitError(ExitKubernetesError, err)
			}
			if !quiet {
				logger.Info(
					"kubernetes connection test passed (context=%s cluster=%s server=%s)",
					meta.Context,
					meta.Cluster,
					meta.Server,
				)
			}
			return nil
		}

		collectorSvc := collector.New(cfg)
		collectorSvc.SetBuildInfo(buildVersion, buildCommit, buildBranch, buildDate)
		collectorSvc.SetMessage(message)

		if listJobs {
			ctx, cancel := context.WithTimeout(cmd.Context(), cfg.Collection.Timeout)
			defer cancel()
			plans, err := collectorSvc.ListJobs(ctx)
			if err != nil {
				return NewExitError(ExitKubernetesError, fmt.Errorf("list jobs: %w", err))
			}
			for _, p := range plans {
				opt := ""
				if p.Optional {
					opt = " optional"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s -> %s%s args=%v\n", p.Name, p.FileName, opt, p.Args)
			}
			if !quiet {
				logger.Info("planned jobs: %d", len(plans))
			}
			return nil
		}

		ctx, cancel := context.WithTimeout(cmd.Context(), cfg.Collection.Timeout)
		defer cancel()
		collectorSvc.SetHooks(
			func(name string, args []string) {
				logger.Cmd("%s -> %s", name, strings.Join(args, " "))
			},
			func(name string) {
				logger.OK("%s completed", name)
			},
			func(name string, err error) {
				logger.Error("%s failed: %v", name, err)
			},
		)
		summary, err := collectorSvc.Run(ctx)
		if err != nil {
			logger.Error("collection failed: %v", err)
			if !skipNotifications() && notifier.ShouldNotifyAbort(cfg) {
				notifierSvc := notifier.NewFanOut(cfg)
				if notifyErr := notifierSvc.NotifyFailure(ctx, summary, err.Error()); notifyErr != nil {
					logger.Error("failure notification failed: %v", notifyErr)
					// Notify on abort failed *after* the collect itself aborted.
					// Surface the original collect error so scripts see the real
					// cause; the notify failure is logged but does not override
					// the exit category — the user-facing failure is the collect.
					return NewExitError(ExitCollectAborted, fmt.Errorf("collect logs: %w", err))
				}
			}
			return NewExitError(ExitCollectAborted, fmt.Errorf("collect logs: %w", err))
		}

		// Archive-trust #106: upload before success notify so a flaky Slack
		// webhook cannot skip pushing evidence off the node.
		var uploadFailed error
		if summary.ArchivePath != "" && uploader.ShouldUpload(cfg) && !skipUploads() {
			uploadSvc := uploader.NewFanOut(cfg)
			for _, outcome := range uploadSvc.Upload(ctx, summary.ArchivePath, summary) {
				if outcome.Err != nil {
					logger.Error("%s upload failed: %v", outcome.Provider, outcome.Err)
					if uploadFailed == nil {
						uploadFailed = fmt.Errorf("%s upload failed: %w", outcome.Provider, outcome.Err)
					}
					continue
				}
				logger.OK("%s", uploader.FormatResult(outcome.Result))
			}
		}

		if !skipNotifications() {
			notifierSvc := notifier.NewFanOut(cfg)
			if uploadFailed != nil {
				if notifyErr := notifierSvc.NotifyFailure(ctx, summary, uploadFailed.Error()); notifyErr != nil {
					logger.Error("failure notification failed: %v", notifyErr)
					return NewExitError(ExitNotifyFailed, fmt.Errorf("send failure notifications: %w", notifyErr))
				}
			} else {
				if notifyErr := notifierSvc.Notify(ctx, summary); notifyErr != nil {
					logger.Error("notification failed: %v", notifyErr)
					return NewExitError(ExitNotifyFailed, fmt.Errorf("send notifications: %w", notifyErr))
				}
				if notifier.ShouldNotifyPartialFailure(cfg, summary) {
					if notifyErr := notifierSvc.NotifyFailure(ctx, summary, ""); notifyErr != nil {
						logger.Error("failure notification failed: %v", notifyErr)
						return NewExitError(ExitNotifyFailed, fmt.Errorf("send failure notifications: %w", notifyErr))
					}
				}
			}
		}

		if uploadFailed != nil {
			return NewExitError(ExitUploadFailed, uploadFailed)
		}

		if !quiet {
			logger.Info("output dir: %s", summary.OutputDir)
			logger.Info("archive: %s", summary.ArchivePath)
			logger.Info("jobs: total=%d success=%d failed=%d", summary.Total, summary.Success, summary.Failed)
		}

		// ROADMAP #42: --summary footer. Computes unhealthy pod counts via a
		// single list-pods walk and feeds them to the formatter.
		outputForm := strings.ToLower(strings.TrimSpace(collectOutputForm))
		if outputForm == "json" {
			b, mErr := json.MarshalIndent(summary, "", "  ")
			if mErr != nil {
				return NewExitError(ExitCollectAborted, fmt.Errorf("marshal summary: %w", mErr))
			}
			fmt.Fprintln(cmd.OutOrStdout(), string(b))
		} else if summaryFlag {
			unhealthy, uerr := collectorSvc.CountUnhealthyPods(ctx)
			if uerr != nil && !quiet {
				logger.Warn("unhealthy-pod-count failed: %v", uerr)
			}
			collector.WriteSummary(cmd.OutOrStdout(), summary, "", unhealthy)
		}

		if summary.Failed > 0 {
			for _, failure := range summary.Failures {
				logger.Warn("job failure: %s", failure)
			}
		}
		// ROADMAP #82: --strict mode — exit 5 when partial failures >= threshold.
		if strictMode && summary.Failed >= strictThreshold {
			return NewExitErrorf(ExitPartialFailed, "partial failures (failed=%d) >= threshold (%d)", summary.Failed, strictThreshold)
		}
		return nil
	},
}

// Execute runs the CLI with a background context.
func Execute() error {
	return ExecuteContext(context.Background())
}

// ExecuteContext runs the CLI with the given context (signal cancellation, timeouts).
func ExecuteContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	rootCmd.SetContext(ctx)
	err := rootCmd.ExecuteContext(ctx)
	if errors.Is(err, ErrVersionPrinted) {
		return nil
	}
	return err
}

// ResetPersistentCLI restores root and subcommand flags to defaults (for tests calling Execute from main package).
func ResetPersistentCLI() {
	resetFlags := func(cmd *cobra.Command) {
		cmd.PersistentFlags().VisitAll(func(f *pflag.Flag) {
			_ = f.Value.Set(f.DefValue)
			f.Changed = false
		})
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			_ = f.Value.Set(f.DefValue)
			f.Changed = false
		})
	}
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		resetFlags(cmd)
		for _, sub := range cmd.Commands() {
			walk(sub)
		}
	}
	walk(rootCmd)
}

// SetBuildInfo injects build metadata used by --version.
func SetBuildInfo(version, commit, branch, date string) {
	buildVersion = version
	buildCommit = commit
	buildBranch = branch
	buildDate = date
}

func init() {
	rootCmd.PersistentPreRunE = versionPreRun
	initVersionFlags(rootCmd)
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "Path to YAML config file")
	rootCmd.PersistentFlags().BoolVar(&printSampleConfig, "print-sample-config", false, "Print sample groot.yml and exit")
	rootCmd.PersistentFlags().BoolVar(&testConnection, "test-connection", false, "Validate Kubernetes connectivity and exit")
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "Enable detailed command execution output")
	rootCmd.PersistentFlags().BoolVar(&quiet, "quiet", false, "Suppress normal console output (INFO/WARN/CMD/OK); does not affect webhooks or other notify integrations")
	rootCmd.PersistentFlags().BoolVar(&noNotify, "no-notify", false, "Skip all notify integrations after collect (Slack, Discord, Teams, PagerDuty, Telegram, generic). Also honored when env GROOT_NO_NOTIFY is 1/true/yes")
	rootCmd.PersistentFlags().BoolVar(&noUpload, "no-upload", false, "Skip post-collect archive upload (S3/GCS). Also honored when env GROOT_NO_UPLOAD is 1/true/yes")
	rootCmd.PersistentFlags().BoolVar(&noColor, "no-color", false, "Disable colorized console output")
	rootCmd.PersistentFlags().StringVar(&message, "message", "", "Custom suffix appended to capture output names")
	rootCmd.PersistentFlags().StringVar(&kubeconfigOverride, "kubeconfig", "", "Override kubeconfig path for the Kubernetes API client")
	collectCmd.Flags().StringVar(&collectLogsSince, "since", "", "Pod logs only: --since duration (e.g. 24h, 45m; bare number means hours). Overrides collection.pod_logs_since in config when set")
	collectCmd.Flags().BoolVar(&listJobs, "list-jobs", false, "Print planned collection jobs and exit without writing output")
	collectCmd.Flags().BoolVar(&summaryFlag, "summary", false, "After a successful collect, print a one-screen human-readable summary (jobs, duration, archive, unhealthy pod counts)")
	collectCmd.Flags().StringVar(&collectOutputForm, "output", "text", "Output format after collect: text or json")
	collectCmd.Flags().BoolVar(&strictMode, "strict", false, "Exit with code 5 when partial job failures >= threshold (default 1; see --strict-threshold)")
	collectCmd.Flags().IntVar(&strictThreshold, "strict-threshold", 1, "Minimum failed job count to trigger exit 5 when --strict is set")
	rootCmd.AddCommand(collectCmd, versionCmd, newCompletionCmd(), newValidateCmd(), newInspectCmd(), newAnalyzeCmd(), newNotifyCmd())
}

type connMeta struct {
	Context string
	Cluster string
	Server  string
}

func applyKubeconfigFlag(cfg *config.Config) {
	if cfg == nil || kubeconfigOverride == "" {
		return
	}
	cfg.Kubeconfig = config.ExpandKubeconfig(kubeconfigOverride)
}

func runConnectionTest(ctx context.Context, cfg config.Config) (connMeta, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	rc, err := kubeloader.RESTConfig(cfg.Kubeconfig)
	if err != nil {
		return connMeta{}, fmt.Errorf("kubeconfig: %w", err)
	}
	cs, err := kubernetes.NewForConfig(rc)
	if err != nil {
		return connMeta{}, fmt.Errorf("kubernetes client: %w", err)
	}
	if _, err := cs.CoreV1().Namespaces().List(ctx, metav1.ListOptions{Limit: 1}); err != nil {
		return connMeta{}, fmt.Errorf("list namespaces: %w", err)
	}

	collectorSvc := collector.New(cfg)
	meta, err := collectorSvc.ReadKubeMetadata(ctx)
	if err != nil {
		return connMeta{}, fmt.Errorf("read kube metadata: %w", err)
	}

	return connMeta{
		Context: valueOrUnknown(meta.Context),
		Cluster: valueOrUnknown(meta.Cluster),
		Server:  valueOrUnknown(meta.Server),
	}, nil
}

func valueOrUnknown(value string) string {
	if strings.TrimSpace(value) == "" {
		return "unknown"
	}
	return value
}

func skipNotifications() bool {
	if noNotify {
		return true
	}
	v := strings.TrimSpace(strings.ToLower(os.Getenv("GROOT_NO_NOTIFY")))
	return v == "1" || v == "true" || v == "yes"
}

func skipUploads() bool {
	if noUpload {
		return true
	}
	v := strings.TrimSpace(strings.ToLower(os.Getenv("GROOT_NO_UPLOAD")))
	return v == "1" || v == "true" || v == "yes"
}
