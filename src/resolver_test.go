package main

import (
	"context"
	"errors"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/tools/cache"
)

func TestKubernetesPodResolverResolvesPodIPFromInformerCache(t *testing.T) {
	resolver, cancel := newTestPodResolver(t, &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "pod-a", Namespace: "default"},
		Status:     corev1.PodStatus{PodIP: "10.244.1.23"},
	})
	defer cancel()

	got, err := resolver.ResolvePodIP(context.Background(), "pod-a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.String() != "10.244.1.23" {
		t.Fatalf("got %q, want 10.244.1.23", got.String())
	}
}

func TestKubernetesPodResolverReturnsNotFound(t *testing.T) {
	resolver, cancel := newTestPodResolver(t)
	defer cancel()

	_, err := resolver.ResolvePodIP(context.Background(), "missing")
	if !errors.Is(err, ErrPodNotFound) {
		t.Fatalf("got %v, want %v", err, ErrPodNotFound)
	}
}

func TestKubernetesPodResolverReturnsNoIP(t *testing.T) {
	resolver, cancel := newTestPodResolver(t, &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "pod-a", Namespace: "default"},
	})
	defer cancel()

	_, err := resolver.ResolvePodIP(context.Background(), "pod-a")
	if !errors.Is(err, ErrPodNoIP) {
		t.Fatalf("got %v, want %v", err, ErrPodNoIP)
	}
}

func newTestPodResolver(t *testing.T, pods ...*corev1.Pod) (*KubernetesPodResolver, context.CancelFunc) {
	t.Helper()

	clientObjects := make([]runtime.Object, 0, len(pods))
	for _, pod := range pods {
		clientObjects = append(clientObjects, pod)
	}

	clientset := fake.NewSimpleClientset(clientObjects...)
	factory := informers.NewSharedInformerFactoryWithOptions(clientset, 0, informers.WithNamespace("default"))
	podInformer := factory.Core().V1().Pods()
	podSharedInformer := podInformer.Informer()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	factory.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), podSharedInformer.HasSynced) {
		cancel()
		t.Fatalf("pod informer cache did not sync")
	}

	return NewKubernetesPodResolver(podInformer.Lister(), "default"), cancel
}
