package processor

import (
	"os"
	"testing"

	"github.com/pb33f/libopenapi"
)

func TestCreatesAllModels(t *testing.T) {
	ribbonQuest, err := os.ReadFile("test/ribbon-quest.yml")
	if err != nil {
		t.Fatalf("cannot read test specification: %v", err)
	}

	document, err := libopenapi.NewDocument(ribbonQuest)
	if err != nil {
		t.Fatalf("cannot create new document: %v", err)
	}

	v3Model, err := document.BuildV3Model()
	if err != nil {
		t.Fatalf("cannot create v3 model from document: %v", err)
	}

	result, err := GetModels(v3Model.Model)
	if err != nil {
		t.Fatalf("cannot get models: %v", err)
	}

	if v3Model.Model.Components == nil || v3Model.Model.Components.Schemas == nil {
		t.Fatal("test specification has no component schemas")
	}

	for model := range v3Model.Model.Components.Schemas.KeysFromOldest() {
		if _, ok := result[model]; !ok {
			t.Errorf("result does not contain model %q", model)
		}
	}

	for model, actual := range result {
		expected, err := os.ReadFile("expected/model/" + model + ".golden")
		if err != nil {
			t.Errorf("cannot read expected model %q: %v", model, err)
			continue
		}

		if actual != string(expected) {
			t.Errorf("model %q does not match expected content\n got: %q\nwant: %q", model, actual, string(expected))
		}
	}
}
