package api

import "encoding/json"

const BaseURL = "https://hidevlab.huawei.com/hidevlabgatewayservice/com.huawei.ipd.hicomputing.lab:hidevlabservice"
const UserInfo = "/hidevlabservice/hwaccount/getUserInfo"

type Request struct {
	Method string `json:"method"`
	Path   string `json:"-"`
	Body   any    `json:"body"`
}

type Response struct {
	receivedToken bool
	Code          int             `json:"code"`
	HTTPCode      int             `json:"httpCode"`
	Data          json.RawMessage `json:"data"`
	Raw           json.RawMessage `json:"-"`
}
