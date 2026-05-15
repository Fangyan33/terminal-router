package main

import (
	"errors"
	"net"
	"regexp"
	"strings"
)

var (
	ErrMissingHost     = errors.New("missing host")
	ErrHostSuffix      = errors.New("host does not match configured suffix")
	ErrInvalidPodName  = errors.New("invalid pod name in host")
	podNameLabelRegexp = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
)

func ExtractPodNameFromHost(host, suffix string) (string, error) {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return "", ErrMissingHost
	}

	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(host, ".")

	var podName string
	if suffix != "" {
		if !strings.HasSuffix(host, suffix) {
			return "", ErrHostSuffix
		}
		podName = strings.TrimSuffix(host, suffix)
	} else {
		podName = strings.Split(host, ".")[0]
	}

	if !validPodNameLabel(podName) {
		return "", ErrInvalidPodName
	}
	return podName, nil
}

func validPodNameLabel(value string) bool {
	return len(value) > 0 && len(value) <= 63 && podNameLabelRegexp.MatchString(value)
}
