//go:build android

package core

func getShippedLibraries() map[string]string {
	return map[string]string{"onnxruntime": "libonnxruntime.so"}
}
