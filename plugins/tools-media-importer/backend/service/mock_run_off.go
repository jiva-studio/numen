//go:build !numen_debug

package service

func chooseFetcherOpener(normal openFetcher) openFetcher { return normal }
