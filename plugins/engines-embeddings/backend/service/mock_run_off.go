//go:build !numen_debug

package service

func chooseLocalModel(normal localModel) localModel { return normal }
