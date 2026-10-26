package replica

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestWireFilenameBytes(t *testing.T) {
	for _, name := range []string{"\xffname", wireBytePrefix + "literal", "é"} {
		req := WireRequest{Path: name, Target: name, Subpaths: []string{name}, Data: "AA=="}
		b, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var got WireRequest
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, req) || req.Subpaths[0] != name {
			t.Fatalf("request changed: %#v", got)
		}
		res := WireResponse{Result: WireResult{Infos: map[string]*WireInfo{name: {Link: name}}, Errs: map[string]string{name: name}}}
		b, err = json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		var reply WireResponse
		if err := json.Unmarshal(b, &reply); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(reply, res) || res.Result.Infos[name].Link != name {
			t.Fatalf("response changed: %#v", reply)
		}
	}
}

func TestWireRejectsMalformedByteEncoding(t *testing.T) {
	var req WireRequest
	if err := json.Unmarshal([]byte(`{"path":"~unison-bytes:!"}`), &req); err == nil {
		t.Fatal("accepted invalid base64")
	}
}
