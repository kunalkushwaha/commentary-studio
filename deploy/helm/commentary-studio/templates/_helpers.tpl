{{/* Expand the chart name. */}}
{{- define "cs.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/* Fully qualified app name. */}}
{{- define "cs.fullname" -}}
{{- printf "%s-%s" .Release.Name (include "cs.name" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/* Common labels. */}}
{{- define "cs.labels" -}}
app.kubernetes.io/name: {{ include "cs.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{/* Selector labels for a given component. */}}
{{- define "cs.selectorLabels" -}}
app.kubernetes.io/name: {{ include "cs.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{/* Service account name. */}}
{{- define "cs.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "cs.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{/* Spine image ref. */}}
{{- define "cs.spineImage" -}}
{{- printf "%s:%s" .Values.image.spine.repository (default .Chart.AppVersion .Values.image.spine.tag) -}}
{{- end -}}

{{/* Generation image ref. */}}
{{- define "cs.generationImage" -}}
{{- printf "%s:%s" .Values.image.generation.repository (default .Chart.AppVersion .Values.image.generation.tag) -}}
{{- end -}}
