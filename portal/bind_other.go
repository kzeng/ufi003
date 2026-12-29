//go:build !linux

package main

import "net"

func onWifi() net.ListenConfig { panic("board service requires Linux") }
