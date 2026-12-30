package core

func getShippedLibraries(goos string) map[string]string {
	if goos == "android" {
		return map[string]string{"onnxruntime": "libonnxruntime.so"}
	}
	return nil
}
