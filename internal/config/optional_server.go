package config

import "fmt"

type (
	gateConfig   = GateConfig
	tailerConfig = TailerConfig
)

func (c *GateConfig) UnmarshalYAML(unmarshal func(any) error) error {
	type GateConfig gateConfig
	return unmarshalOptionalServer(&c.StatusServer, func() error {
		return unmarshal((*GateConfig)(c))
	})
}

func (c *TailerConfig) UnmarshalYAML(unmarshal func(any) error) error {
	type TailerConfig tailerConfig
	return unmarshalOptionalServer(&c.Server, func() error {
		return unmarshal((*TailerConfig)(c))
	})
}

func (c *GateConfig) CheckStatusServer() error {
	return checkPort("status_server.port", c.StatusServer)
}

func (c *TailerConfig) CheckServer() error {
	return checkPort("server.port", c.Server)
}

func unmarshalOptionalServer(server **ServerConfig, unmarshal func() error) error {
	missing := &ServerConfig{}
	*server = missing
	err := unmarshal()
	switch *server {
	case missing:
		*server = nil
	case nil:
		*server = &ServerConfig{}
	}
	return err
}

func checkPort(setting string, server *ServerConfig) error {
	if server != nil && server.Port == 0 {
		return fmt.Errorf("%s is missing", setting)
	}
	return nil
}
