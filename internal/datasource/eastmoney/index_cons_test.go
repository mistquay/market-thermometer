package eastmoney

import (
	"slices"
	"testing"
)

func TestParseIndexComponents(t *testing.T) {
	body := []byte(`{"result":{"pages":2,"data":[{"SECURITY_CODE":"000001","TYPE":"1"},{"SECURITY_CODE":"600519","TYPE":"1"},{"SECURITY_CODE":"000002","TYPE":"6"},{"SECURITY_CODE":"BAD","TYPE":"1"}],"count":300},"success":true,"message":"ok","code":0}`)
	codes, pages, err := ParseIndexComponents(body, "1")
	if err != nil {
		t.Fatal(err)
	}
	if pages != 2 || !slices.Equal(codes, []string{"000001", "600519"}) {
		t.Fatalf("codes=%v pages=%d", codes, pages)
	}
	if _, _, err := ParseIndexComponents([]byte(`{"result":null,"success":false,"message":"返回数据为空"}`), "1"); err == nil {
		t.Fatal("失败响应应报错")
	}
	if IndexComponentTypes["000300"] != "1" || IndexComponentTypes["000510"] != "6" {
		t.Fatal("指数与报表 TYPE 对照")
	}
}
