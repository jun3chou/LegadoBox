//go:build !unix

package main

func catalogIdle(string) bool { return false }
