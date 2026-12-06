package zhihucli

import (
	"errors"
	"strings"
	"testing"
)

func TestParseItemsEnvelope(t *testing.T) {
	raw := []byte(`{"Code":0,"Message":"","Data":{"Items":[
		{"Title":"回答一","Url":"https://www.zhihu.com/question/1","AuthorName":"甲","ContentText":"摘要一"},
		{"Title":"无链接","Url":"","AuthorName":"乙","ContentText":"丢弃"}
	]}}`)
	items, err := parseItems(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items=%d want 1", len(items))
	}
	if items[0].Author != "甲" || items[0].URL == "" {
		t.Fatalf("unexpected item %+v", items[0])
	}
}

func TestParseItemsArrayFallback(t *testing.T) {
	raw := []byte(`{"Code":0,"Data":[{"Title":"a","URL":"https://example.org/x","Summary":"s"}]}`)
	items, err := parseItems(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ContentText != "s" {
		t.Fatalf("unexpected %+v", items)
	}
}

func TestParseItemsCodeError(t *testing.T) {
	_, err := parseItems([]byte(`{"Code":10001,"Message":"auth required"}`))
	if err == nil {
		t.Fatal("want error")
	}
	if !strings.Contains(err.Error(), "auth required") {
		t.Fatalf("err=%v", err)
	}
}

func TestQuotaCodeError(t *testing.T) {
	if !errors.Is(codeError(30001, "quota"), ErrCLIQuota) {
		t.Fatal("30001 should map to ErrCLIQuota")
	}
}
