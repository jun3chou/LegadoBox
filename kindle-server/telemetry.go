package main

type SystemTelemetry struct {
	Model            string  `json:"model"`
	ModelFamily      string  `json:"modelFamily"`
	ModelCode        string  `json:"modelCode,omitempty"`
	Hardware         string  `json:"hardware,omitempty"`
	Firmware         string  `json:"firmware"`
	Kernel           string  `json:"kernel"`
	Screen           string  `json:"screen"`
	UptimeSec        int64   `json:"uptimeSec"`
	LoadAvg          string  `json:"loadAvg"`
	MemTotalBytes    uint64  `json:"memTotalBytes"`
	MemAvailBytes    uint64  `json:"memAvailBytes"`
	BatteryLevel     int     `json:"batteryLevel"`
	BatteryStatus    string  `json:"batteryStatus"`
	BatteryTempC     float64 `json:"batteryTempC"`
	BatteryVoltageMv int     `json:"batteryVoltageMv"`
	Frontlight       int     `json:"frontlight"`
	FrontlightWarmth int     `json:"frontlightWarmth"`
	WifiSsid         string  `json:"wifiSsid"`
	WifiSignalDbm    int     `json:"wifiSignalDbm"`
	WifiQuality      int     `json:"wifiQuality"`
	IP               string  `json:"ip"`
	MdnsHost         string  `json:"mdnsHost,omitempty"`
}
