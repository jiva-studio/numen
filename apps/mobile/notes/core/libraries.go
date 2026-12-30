package core

func getShippedLibraries(goos string) map[string]string {
	switch goos {
	case "android":
		return map[string]string{"onnxruntime": "libonnxruntime.so"}
	case "ios":
		return map[string]string{"onnxruntime": "@rpath/onnxruntime.framework/onnxruntime"}
	}
	return nil
}
