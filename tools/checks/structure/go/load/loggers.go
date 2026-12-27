package load

import "strings"

func getLoggerPackages() map[string]bool {
	return map[string]bool{
		"log": true, "slog": true, "logrus": true, "zap": true,
		"zerolog": true, "logr": true, "glog": true, "klog": true,
	}
}

// IsLoggerPackage reports whether an import path is a logger of the standard library or of a third party, by its last
// element.
func IsLoggerPackage(to string) bool {
	return getLoggerPackages()[to[strings.LastIndex(to, "/")+1:]]
}
