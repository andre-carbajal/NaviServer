package loader

import (
	"context"
	"fmt"
)

type loaderFactory func() ServerLoader

var loaderFactories = map[string]loaderFactory{
	"vanilla":  func() ServerLoader { return NewVanillaLoader() },
	"paper":    func() ServerLoader { return NewPaperLoader() },
	"fabric":   func() ServerLoader { return NewFabricLoader() },
	"forge":    func() ServerLoader { return NewForgeLoader() },
	"neoforge": func() ServerLoader { return NewNeoForgeLoader() },
}

func RegisterLoaderForTest(loaderType string, factory loaderFactory) func() {
	previous, hadPrevious := loaderFactories[loaderType]
	loaderFactories[loaderType] = factory
	return func() {
		if hadPrevious {
			loaderFactories[loaderType] = previous
			return
		}
		delete(loaderFactories, loaderType)
	}
}

func GetLoader(loaderType string) (ServerLoader, error) {
	factory, ok := loaderFactories[loaderType]
	if !ok {
		return nil, fmt.Errorf("loader type '%s' not supported", loaderType)
	}
	return factory(), nil
}

func GetLoaderVersions(loaderType string, options LoaderOptions) ([]string, error) {
	loader, err := GetLoaderContext(options.Context, loaderType)
	if err != nil {
		return nil, err
	}
	return loader.GetSupportedVersions(options)
}

func GetLoaderMetadata(loaderType string, options LoaderOptions) (*LoaderMetadata, error) {
	loader, err := GetLoaderContext(options.Context, loaderType)
	if err != nil {
		return nil, err
	}
	return loader.GetMetadata(options)
}

func GetAvailableLoaders() []string {
	return []string{"vanilla", "paper", "fabric", "forge", "neoforge"}
}

// GetLoaderContext binds provider HTTP and installer cancellation to one operation.
func GetLoaderContext(ctx context.Context, loaderType string) (ServerLoader, error) {
	l, err := GetLoader(loaderType)
	if err != nil {
		return nil, err
	}
	switch v := l.(type) {
	case *VanillaLoader:
		v.Context = ctx
	case *PaperLoader:
		v.Context = ctx
	case *FabricLoader:
		v.Context = ctx
	case *ForgeLoader:
		v.Context = ctx
	case *NeoForgeLoader:
		v.Context = ctx
	}
	return l, nil
}
