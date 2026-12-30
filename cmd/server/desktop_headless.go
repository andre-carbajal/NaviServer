//go:build headless

package main

import "naviserver/internal/logging"

func openBrowser(_ string) {}

func runDesktop() {
	headless = true
	logging.Component("daemon").Info("built with headless tag; running in headless mode")
	runHeadless()
}
