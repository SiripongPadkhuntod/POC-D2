package domain

type StreamStats struct {
	TotalStreams     int            `json:"total_streams"`
	TotalViewerCount int            `json:"total_viewercount"`
	Servers          []StreamServer `json:"servers"`
}

type StreamServer struct {
	Server      string       `json:"server"`
	Connect     bool         `json:"connect"`
	Capacity    int          `json:"capacity"`
	Stream      int          `json:"stream"`
	ViewerCount int          `json:"viewercount"`
	Streams     []LiveStream `json:"streams"`
}

type LiveStream struct {
	StreamID     string  `json:"streamId"`
	ViewerCount  int     `json:"ViewerCount"`
	VideoHeight  *int    `json:"videoHeight,omitempty"`
	VideoWidth   *int    `json:"videoWidth,omitempty"`
	VideoBitrate *int    `json:"videoBitrate,omitempty"`
	AudioBitrate *int    `json:"audioBitrate,omitempty"`
	VideoCodec   *string `json:"videoCodec,omitempty"`
}
