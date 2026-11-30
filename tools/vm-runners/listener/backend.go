package main

import "context"

type Instance struct {
	Name string
	Host string
}

type Backend interface {
	CreateInstance(ctx context.Context, image, name string) (Instance, error)
	RunCommand(ctx context.Context, instance Instance, script, stdin string) (string, error)
	DestroyInstance(ctx context.Context, instance Instance) error
	FindImage(ctx context.Context, prefix string) (string, error)
	DestroyLeftovers(ctx context.Context, prefix string) error
}
