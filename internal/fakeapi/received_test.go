package fakeapi

import (
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestReceivedValues(t *testing.T) {
	cfg, err := Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	supplied := "pql-synthetic-presented-value"
	req := httptest.NewRequest("GET", "/api/widgets", nil)
	req.Header.Set(cfg.Credential.Header, supplied)
	api.ServeHTTP(httptest.NewRecorder(), req)
	got := api.ReceivedValues()
	if !reflect.DeepEqual(got, []string{supplied}) {
		t.Fatal("received values differ")
	}
	got[0] = "changed"
	if !reflect.DeepEqual(api.ReceivedValues(), []string{supplied}) {
		t.Fatal("snapshot aliases API memory")
	}
}
