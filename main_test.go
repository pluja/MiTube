package main

import "testing"

func TestSearchModelNeedsTheFaceService(t *testing.T) {
	if api, err := searchEndpoint("http://ml:3003", ""); err != nil || api.Enabled() {
		t.Errorf("no model: %+v %v, want search by pictures off", api, err)
	}
	if api, err := searchEndpoint("http://ml:3003", "ViT-B-32__openai"); err != nil || api.URL != "http://ml:3003" || api.Model != "ViT-B-32__openai" {
		t.Errorf("a model and the service: %+v %v", api, err)
	}
	if _, err := searchEndpoint("", "ViT-B-32__openai"); err == nil {
		t.Error("a model without the service started")
	}
}
