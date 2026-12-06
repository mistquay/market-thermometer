package research

import "golang.org/x/text/encoding/simplifiedchinese"

func gbkEncode(s string) ([]byte, error) { return simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s)) }
