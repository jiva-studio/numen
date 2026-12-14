package plugindependency_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugindependency"
)

const (
	speechPlugin   = "md.example.speech"
	speechEncoder  = "speech-encoder"
	encoderAddress = "https://models.example.org/speech-encoder.bin"
)

func getEncoderDigest() string { return strings.Repeat("ab", 32) }

// declaredModels is the models each plugin's manifest declares.
type declaredModels map[string]manifest.DependencyRequirement

func (d declaredModels) FindModelDependency(_, id string) (manifest.DependencyRequirement, bool) {
	req, isDeclared := d[id]
	return req, isDeclared
}

func getNoRegistry() pluginport.DependencyRegistry { return nil }

func TestFetchFailsWhereTheInstallationHasNoRegistry(t *testing.T) {
	path, err := plugindependency.NewFetch(getNoRegistry).Execute(t.Context(), encoderAddress, strings.ToUpper(getEncoderDigest()))

	if err == nil || path != "" {
		t.Fatalf("Execute() = (%q, %v), want an error for the missing registry", path, err)
	}
}

func TestFetchDeclaredModelFailsWhereTheInstallationHasNoRegistry(t *testing.T) {
	models := declaredModels{speechEncoder: {ID: speechEncoder, Kind: manifest.DependencyKindModel, SourceURL: encoderAddress, ChecksumSHA256: getEncoderDigest()}}

	path, err := plugindependency.NewFetchDeclaredModel(models, getNoRegistry).Execute(t.Context(), speechPlugin, speechEncoder)

	if err == nil || path != "" {
		t.Fatalf("Execute() = (%q, %v), want an error for the missing registry", path, err)
	}
}

func TestFetchDeclaredModelFailsForAModelDeclaredWithoutAChecksum(t *testing.T) {
	models := declaredModels{speechEncoder: {ID: speechEncoder, Kind: manifest.DependencyKindModel, SourceURL: encoderAddress}}

	path, err := plugindependency.NewFetchDeclaredModel(models, getNoRegistry).Execute(t.Context(), speechPlugin, speechEncoder)

	if !errors.Is(err, manifest.ErrInvalidDependency) || path != "" {
		t.Fatalf("Execute() = (%q, %v), want %v", path, err, manifest.ErrInvalidDependency)
	}
}
