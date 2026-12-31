package providers

import (
	"math"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

func TestToriGatewayQuotaCardsRejectInvalidUse(t *testing.T) {
	v, err := jsonx.Parse([]byte(`{"data":[
		{"name":"Invalid","provider":"claude","windows":[
			{"name":"missing"},{"name":"null","used":null},{"name":"string","used":"0"},
			{"name":"bool","used":false},{"name":"object","used":{}},{"name":"array","used":[]},
			{"name":"negative","used":-1},{"name":"overflow","used":1e309},{"name":"underflow","used":-1e309}
		]},
		{"name":"Mixed","provider":"claude","windows":[
			{"name":"invalid group","pool":"shared"},{"name":"model","pool":"shared","family":"Model","used":54},
			{"name":"genuine zero","used":0},{"name":"overage","used":130},
			{"name":"text","text":"12 left","used":false},{"name":"no limit","unlimited":true,"display":"Unlimited"}
		]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	o, _ := jsonx.AsObject(v)
	items := o.Val("data").([]any)
	cards := magpieQuotaCards(items)
	if len(cards) != 2 {
		t.Fatalf("expected cards for both providers: %+v", cards)
	}
	want := `[{"name":"Mixed","provider":"claude","windows":[{"name":"model","used":54},{"name":"genuine zero","used":0},{"name":"overage","used":100},{"name":"text","text":"12 left"},{"name":"no limit","display":"Unlimited","unlimited":true}]},{"name":"Invalid","provider":"claude","windows":[]}]`
	if got := jsonx.MarshalString(cards); got != want {
		t.Fatalf("invalid usage should be omitted without masking valid sibling, text, unlimited or zero\ngot  %s\nwant %s", got, want)
	}
}

func TestToriGatewayQuotaCardsRejectNonfiniteRuntimeUsage(t *testing.T) {
	root := jsonx.NewObject()
	root.Set("name", "Account")
	var windows []any
	for i, value := range []any{math.NaN(), math.Inf(1), math.Inf(-1), int64(0), float64(15.25), int(250), int(-2)} {
		w := jsonx.NewObject()
		w.Set("name", string(rune('a'+i)))
		w.Set("used", value)
		windows = append(windows, w)
	}
	root.Set("windows", windows)
	got := magpieQuotaCards([]any{root})
	want := `[{"name":"Account","windows":[{"name":"d","used":0},{"name":"e","used":15.25},{"name":"f","used":100}]}]`
	if got := jsonx.MarshalString(got); got != want {
		t.Fatalf("got %s; want %s", got, want)
	}
}
