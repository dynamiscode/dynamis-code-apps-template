package config

import "os"

type RootConfig struct {
	Config
	AgentConfig
	FilesConfig
	ClientsConfig
}

func Load() (RootConfig, error) {
	return LoadRootFrom(os.LookupEnv)
}
func LoadFrom(lookup LookupEnv) (RootConfig, error) {
	return LoadRootFrom(lookup)
}
func LoadRootFrom(lookup LookupEnv) (RootConfig, error) {
	shared, err := LoadSharedFrom(lookup)
	if err != nil {
		return RootConfig{}, err
	}
	agent, err := LoadAgentFrom(lookup, shared.PublicURL)
	if err != nil {
		return RootConfig{}, err
	}
	files, err := LoadFilesFrom(lookup)
	if err != nil {
		return RootConfig{}, err
	}
	clients, err := LoadClientsFrom(lookup)
	if err != nil {
		return RootConfig{}, err
	}
	return RootConfig{
		Config: shared, AgentConfig: agent, FilesConfig: files, ClientsConfig: clients,
	}, nil
}
