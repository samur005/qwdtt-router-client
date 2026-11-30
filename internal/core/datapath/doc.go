// Package datapath contains the qWDTT client datapath derived from
// SpaceNeuroX/qwdtt-openwrt (commit 1d350b54976ef933e906ebfb978a3d0f0cb1c2a3,
// GPL-3.0). See the project NOTICE file for attribution.
//
// The original files lived in package main. They were adapted here as a
// library (package datapath) so qwdtt-router can start and stop the core
// without a process-level CLI. Protocol behaviour is unchanged: GETCONF /
// GETCONF_RAW / AUTH, WDTT-WRAP-v1, RTP-obfs ChaCha20-Poly1305, VK TURN, DTLS.
package datapath
