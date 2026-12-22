// Package service adapts the deploy-agent process to the host service manager.
package service

import (
	"errors"
	"strings"

	platformservice "github.com/kardianos/service"
)

type Spec struct {
	Name             string
	DisplayName      string
	Description      string
	Executable       string
	Arguments        []string
	WorkingDirectory string
	UserService      bool
	UserName         string
}

type Adapter struct {
	service platformservice.Service
}

func New(spec Spec) (*Adapter, error) {
	if strings.TrimSpace(spec.Name) == "" {
		return nil, errors.New("service: name is required")
	}
	if strings.TrimSpace(spec.Executable) == "" {
		return nil, errors.New("service: executable is required")
	}
	value, err := platformservice.New(nil, &platformservice.Config{
		Name:             spec.Name,
		DisplayName:      spec.DisplayName,
		Description:      spec.Description,
		Executable:       spec.Executable,
		Arguments:        append([]string{}, spec.Arguments...),
		WorkingDirectory: spec.WorkingDirectory,
		UserName:         spec.UserName,
		Option:           platformservice.KeyValue{"UserService": spec.UserService},
	})
	if err != nil {
		return nil, fmtError(err)
	}
	return &Adapter{service: value}, nil
}

func (a *Adapter) Install() error   { return a.service.Install() }
func (a *Adapter) Uninstall() error { return a.service.Uninstall() }
func (a *Adapter) Start() error     { return a.service.Start() }
func (a *Adapter) Stop() error      { return a.service.Stop() }
func (a *Adapter) Restart() error   { return a.service.Restart() }
func (a *Adapter) Platform() string { return a.service.Platform() }

func fmtError(err error) error {
	return errors.New("service: " + err.Error())
}
