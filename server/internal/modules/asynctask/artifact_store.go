package asynctask

// ArtifactMeta describes a stored downloadable task artifact.
type ArtifactMeta struct {
	Name string
	Key  string
	Mime string
	Size int64
}
