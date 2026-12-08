/**
 * Copyright 2026 IBM Corp.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package syncer

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	csiv1 "github.com/IBM/ibm-block-csi-operator/api/v1"
	"github.com/IBM/ibm-block-csi-operator/controllers/internal/crutils"
)

func findContainer(containers []corev1.Container, name string) *corev1.Container {
	for i := range containers {
		if containers[i].Name == name {
			return &containers[i]
		}
	}
	return nil
}

var _ = Describe("csiNodeSyncer registrar lifecycle", func() {
	var s *csiNodeSyncer

	BeforeEach(func() {
		driver := crutils.New(&csiv1.IBMBlockCSI{
			ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "test-ns"},
		}, "1.31")
		s = &csiNodeSyncer{driver: driver}
	})

	It("generates the registrar container without a lifecycle hook", func() {
		registrar := findContainer(s.ensureContainersSpec(), csiNodeDriverRegistrarContainerName)
		Expect(registrar).NotTo(BeNil())
		Expect(registrar.Lifecycle).To(BeNil())
	})

	It("removes the old preStop hook from an existing DaemonSet's registrar", func() {
		nodeLifecycle := &corev1.Lifecycle{
			PreStop: &corev1.LifecycleHandler{
				Exec: &corev1.ExecAction{Command: []string{"/bin/true"}},
			},
		}
		existing := &appsv1.DaemonSet{
			ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{}},
			Spec: appsv1.DaemonSetSpec{
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{}},
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{
								Name:      NodeContainerName,
								Lifecycle: nodeLifecycle,
							},
							{
								Name: csiNodeDriverRegistrarContainerName,
								Lifecycle: &corev1.Lifecycle{
									PreStop: &corev1.LifecycleHandler{
										Exec: &corev1.ExecAction{
											Command: []string{"/bin/sh", "-c", "rm -rf /registration/ibm-block-csi-driver-reg.sock /csi/csi.sock"},
										},
									},
								},
							},
						},
					},
				},
			},
		}
		s.obj = existing

		Expect(s.SyncFn("", "")).To(Succeed())

		containers := existing.Spec.Template.Spec.Containers
		registrar := findContainer(containers, csiNodeDriverRegistrarContainerName)
		Expect(registrar).NotTo(BeNil())
		Expect(registrar.Lifecycle).To(BeNil())
		Expect(registrar.Args).To(ContainElement("--csi-address=$(ADDRESS)"))

		node := findContainer(containers, NodeContainerName)
		Expect(node).NotTo(BeNil())
		Expect(node.Lifecycle).To(Equal(nodeLifecycle))
	})
})
