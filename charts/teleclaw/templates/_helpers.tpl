{{- define "teleclaw.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "teleclaw.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name (include "teleclaw.name" .) | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}

{{- define "teleclaw.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | quote }}
app.kubernetes.io/name: {{ include "teleclaw.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "teleclaw.selectorLabels" -}}
app.kubernetes.io/name: {{ include "teleclaw.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "teleclaw.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "teleclaw.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- required "serviceAccount.name is required when serviceAccount.create=false" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{- define "teleclaw.authSecretName" -}}
{{- default (printf "%s-auth" (include "teleclaw.fullname" .)) .Values.broker.auth.existingSecret }}
{{- end }}

{{- define "teleclaw.runbooksConfigMapName" -}}
{{- if eq .Values.runbooks.source "existingConfigMap" }}
{{- .Values.runbooks.existingConfigMap }}
{{- else }}
{{- printf "%s-runbooks" (include "teleclaw.fullname" .) }}
{{- end }}
{{- end }}
