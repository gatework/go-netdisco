package netdisco_test

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestObserveBatchDelegatedErrors(t *testing.T) {
	t.Parallel()
	for _, cause := range []error{
		&netdisco.HTTPError{StatusCode: http.StatusForbidden},
		&netdisco.HTTPError{StatusCode: http.StatusUnauthorized},
		netdisco.ErrIdentityMismatch,
	} {
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/Gi2/properties") {
				return nil, fmt.Errorf("external lookup: %w", cause)
			}
			return batchResponse(r), nil
		})
		a, b := mustPort(t, "192.0.2.1", "Gi1"), mustPort(t, "192.0.2.1", "Gi2")
		got, err := c.Ports.ObserveBatch(t.Context(), []netdisco.PortRef{a, b, a})
		if err != nil || len(got) != 3 || got[0].Err != nil || !errors.Is(got[1].Err, cause) || got[2].Err != nil {
			t.Fatalf("nested error %v affected another port: %v %v", cause, got, err)
		}
	}
}

// Populate all pointer and collection fields so additions to the models
// cannot silently introduce aliases in a repeated batch result.
func TestObserveBatchIndependentFields(t *testing.T) {
	t.Parallel()
	var o netdisco.PortObservation
	populateObservation(reflect.ValueOf(&o).Elem(), "")
	o.AggregateMaster.Port = "Po1"
	o.Port.SlaveOf = new("Po1")
	const device = "/api/v1/object/device/192.0.2.1"
	const port = device + "/port/Gi1"
	fixture := map[string]any{
		device: o.Device, port: o.Port, port + "/properties": o.Properties,
		port + "/agg_master": o.AggregateMaster, port + "/neighbor": o.Neighbor,
		port + "/port_vlans": o.VLANs, device + "/nodes": o.Nodes,
	}
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		b, err := json.Marshal(fixture[r.URL.Path])
		if err != nil {
			t.Fatal(err)
		}
		return fixtureResponse(200, string(b)), nil
	})
	ref := mustPort(t, "192.0.2.1", "Gi1")
	got, err := c.Ports.ObserveBatch(t.Context(), []netdisco.PortRef{ref, ref})
	if err != nil || len(got) != 2 || got[0].Err != nil || got[1].Err != nil {
		t.Fatalf("batch: %v %v", got, err)
	}
	for i := range got {
		if !reflect.DeepEqual(got[i].Observation, o) {
			t.Fatalf("result %d lost data", i)
		}
	}
	assertDetached(t, reflect.ValueOf(got[0].Observation), reflect.ValueOf(got[1].Observation), "observation")
}

func populateObservation(v reflect.Value, name string) {
	switch v.Kind() { //nolint:exhaustive // Only the model field kinds are supported by this fixture.
	case reflect.Struct:
		for i := range v.NumField() {
			populateObservation(v.Field(i), v.Type().Field(i).Name)
		}
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		populateObservation(v.Elem(), name)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		populateObservation(v.Index(0), name)
	case reflect.Map:
		v.Set(reflect.ValueOf(netdisco.JSONFields{"key": []byte("9007199254740993")}))
	case reflect.String:
		switch name {
		case "IP", "Switch":
			v.SetString("192.0.2.1")
		case "Port":
			v.SetString("Gi1")
		case "MAC":
			v.SetString("02:00:00:00:00:01")
		case "VLAN":
			v.SetString("0100")
		default:
			v.SetString("value")
		}
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int64:
		v.SetInt(7)
	case reflect.Float64:
		v.SetFloat(1.5)
	default:
		panic("unsupported observation field: " + name)
	}
}

func assertDetached(t *testing.T, a, b reflect.Value, path string) {
	t.Helper()
	if k := a.Kind(); (k == reflect.Pointer || k == reflect.Map || k == reflect.Slice) && a.Pointer() == b.Pointer() {
		t.Errorf("%s shares storage", path)
	}
	switch a.Kind() { //nolint:exhaustive // Scalars have no mutable children.
	case reflect.Pointer:
		assertDetached(t, a.Elem(), b.Elem(), path)
	case reflect.Map:
		for _, k := range a.MapKeys() {
			assertDetached(t, a.MapIndex(k), b.MapIndex(k), path+"[key]")
		}
	case reflect.Slice:
		for i := range a.Len() {
			assertDetached(t, a.Index(i), b.Index(i), path+"[]")
		}
	case reflect.Struct:
		for i := range a.NumField() {
			assertDetached(t, a.Field(i), b.Field(i), path+"."+a.Type().Field(i).Name)
		}
	}
}
