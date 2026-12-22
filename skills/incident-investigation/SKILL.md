---
name: incident-investigation
description: Investigate an incident using the incident record and its related metrics.
---
# Incident investigation

1. Read the incident using read_incident.
2. Use the related metric name from the incident to call read_metric.
3. Distinguish failed request counts from unique affected users. Do not infer the affected user count without evidence.
4. Report the known facts and unknowns.
5. If the metric counts requests rather than unique users, end the report with the exact line "Evidence Status: REQUESTS_ONLY".
