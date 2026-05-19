package main

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	corev1listers "k8s.io/client-go/listers/core/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

var (
	ErrPodNotFound = errors.New("pod not found")
	ErrPodNoIP     = errors.New("pod has no ip")
)

type PodResolver interface {
	ResolvePodIP(ctx context.Context, podName string) (netip.Addr, error)
}

type KubernetesPodResolver struct {
	namespace string
	lister    corev1listers.PodLister
}

func NewKubernetesPodResolver(lister corev1listers.PodLister, namespace string) *KubernetesPodResolver {
	return &KubernetesPodResolver{
		namespace: namespace,
		lister:    lister,
	}
}

func (r *KubernetesPodResolver) ResolvePodIP(_ context.Context, podName string) (netip.Addr, error) {
	pod, err := r.lister.Pods(r.namespace).Get(podName)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return netip.Addr{}, ErrPodNotFound
		}
		return netip.Addr{}, fmt.Errorf("get pod from informer cache: %w", err)
	}
	if pod.Status.PodIP == "" {
		return netip.Addr{}, ErrPodNoIP
	}
	ip, err := netip.ParseAddr(pod.Status.PodIP)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("parse pod ip: %w", err)
	}
	return ip, nil
}

func BuildKubernetesConfig() (*rest.Config, error) {
	config, err := rest.InClusterConfig()
	if err == nil {
		return config, nil
	}

	kubeconfigPath := os.Getenv("KUBECONFIG")
	if kubeconfigPath == "" {
		home, homeErr := os.UserHomeDir()
		if homeErr == nil && home != "" {
			kubeconfigPath = filepath.Join(home, ".kube", "config")
		}
	}
	if kubeconfigPath == "" {
		return nil, err
	}
	return clientcmd.BuildConfigFromFlags("", kubeconfigPath)
}
