package sysproxy

type Controller interface {
	Enable(listen string) error
	Disable() error
	Enabled() bool
}

func New(configDir string) Controller { return newPlatformController(configDir) }
