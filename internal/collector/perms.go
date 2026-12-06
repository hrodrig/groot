package collector

// Private capture directory and file modes (archive-trust #102).
const (
	captureDirPerm  = 0o700
	captureFilePerm = 0o600
)
