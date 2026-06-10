# Failing Payments API

This deployment starts two BusyBox containers that print a known message and exit
with code 1. Kubernetes restarts them until they enter `CrashLoopBackOff`, producing
real pod status, logs, and events for the TeleClaw diagnostic runbook.
