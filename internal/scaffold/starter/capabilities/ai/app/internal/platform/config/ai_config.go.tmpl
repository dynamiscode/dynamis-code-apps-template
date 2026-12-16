package config

// AIConfig is the installation-level activation gate for the optional AI
// capability. The default is closed until deployment release verification
// (DCS-504) accepts the provider and deployment evidence.
type AIConfig struct {
	ActivationVerified bool
}

func LoadAIFrom(lookup LookupEnv) (AIConfig, error) {
	verified, err := boolValue(lookup, "AI_ACTIVATION_VERIFIED", false)
	if err != nil {
		return AIConfig{}, err
	}
	return AIConfig{ActivationVerified: verified}, nil
}
