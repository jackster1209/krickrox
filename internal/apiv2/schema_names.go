package apiv2

import (
	"reflect"

	"github.com/Silo-Server/silo-server/internal/catalogseed"
	"github.com/Silo-Server/silo-server/internal/collections/templates"
	"github.com/Silo-Server/silo-server/internal/diagnostics"
	"github.com/Silo-Server/silo-server/internal/nodesource"
	"github.com/Silo-Server/silo-server/internal/onboarding"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
	"github.com/danielgtaylor/huma/v2"
)

// Domain-owned documents have explicit product names in the native contract.
// These names are API identifiers, independent of their Go package spelling.
var domainSchemaNames = map[reflect.Type]string{
	reflect.TypeFor[engine.Lookup]():    "PlaybackEngineLookup",
	reflect.TypeFor[engine.Option]():    "PlaybackEngineOption",
	reflect.TypeFor[engine.Options]():   "PlaybackEngineOptions",
	reflect.TypeFor[engine.Choices]():   "PlaybackEngineChoices",
	reflect.TypeFor[engine.Facts]():     "PlaybackEngineFacts",
	reflect.TypeFor[engine.Reason]():    "PlaybackEngineReason",
	reflect.TypeFor[engine.Winner]():    "PlaybackEngineWinner",
	reflect.TypeFor[engine.Scope]():     "PlaybackEngineScope",
	reflect.TypeFor[engine.Field]():     "PlaybackEngineField",
	reflect.TypeFor[engine.Value]():     "PlaybackEngineValue",
	reflect.TypeFor[engine.Object]():    "PlaybackEngineObject",
	reflect.TypeFor[engine.Link]():      "PlaybackEngineLink",
	reflect.TypeFor[engine.Condition](): "PlaybackEngineCondition",
	reflect.TypeFor[engine.Config]():    "PlaybackEngineConfig",
	reflect.TypeFor[engine.Trace]():     "PlaybackEngineTrace",
	reflect.TypeFor[engine.Template]():  "PlaybackEngineTemplate",
	reflect.TypeFor[engine.Edit]():      "PlaybackEngineEdit",
	reflect.TypeFor[engine.Branch]():    "PlaybackEngineBranch",

	reflect.TypeFor[templates.Catalog]():        "CollectionTemplateCatalog",
	reflect.TypeFor[templates.Template]():       "CollectionTemplate",
	reflect.TypeFor[onboarding.Step]():          "OnboardingStep",
	reflect.TypeFor[onboarding.Flow]():          "OnboardingFlow",
	reflect.TypeFor[diagnostics.IngestResult](): "DiagnosticsIngestResult",
	reflect.TypeFor[catalogseed.PathRewrite]():  "CatalogImportPathRewrite",
	reflect.TypeFor[nodesource.PathMapping]():   "AdminNodePathMapping",
}

func nativeSchemaName(t reflect.Type, hint string) string {
	base := t
	for base.Kind() == reflect.Pointer {
		base = base.Elem()
	}
	if name, ok := domainSchemaNames[base]; ok {
		return name
	}
	return huma.DefaultSchemaNamer(t, hint)
}
