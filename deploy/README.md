# Kubernetes Deployment

This directory contains Kubernetes manifests for deploying the Pi-hole DNS backend.

## Prerequisites

- Kubernetes cluster
- kubectl configured
- Pi-hole instance accessible from the cluster

## Deployment Steps

1. **Create the ConfigMap** (update Pi-hole URL):
   ```bash
   kubectl apply -f configmap.yaml
   ```

2. **Create the Secret**:
   ```bash
   # Copy the example and edit with your values
   cp secret.yaml.example secret.yaml
   # Edit secret.yaml with your Pi-hole password and HMAC secret
   kubectl apply -f secret.yaml
   ```

3. **Deploy the backend**:
   ```bash
   kubectl apply -f deployment.yaml
   kubectl apply -f service.yaml
   ```

4. **Verify deployment**:
   ```bash
   kubectl get pods -l app=dns-pihole-backend
   kubectl logs -l app=dns-pihole-backend
   ```

5. **Test health endpoint**:
   ```bash
   kubectl port-forward svc/dns-pihole-backend 7100:7100
   curl http://localhost:7100/health
   ```

6. **Create DNSClass** (for DNS operator):
   ```bash
   # Update the server URL if needed
   kubectl apply -f dnsclass.yaml.example
   ```

## Configuration

### ConfigMap

Update `configmap.yaml` with your Pi-hole URL:
- `pihole-url`: Full URL to your Pi-hole instance (e.g., `http://pihole:80` or `https://pihole.example.com`)

### Secrets

The secret contains:
- `pihole-password`: Your Pi-hole API password (required)
- `hmac-secret`: HMAC secret for request authentication (optional)

To set your Pi-hole API password:

**Docker Deployment:**
Set the `FTLCONF_webserver_api_password` environment variable when starting Pi-hole.

**Web Interface:**
1. Log into Pi-hole web interface
2. Go to Settings → API / Web interface
3. Set or change the API password

## Customization

### Replicas

To run multiple replicas, update `deployment.yaml`:
```yaml
spec:
  replicas: 3
```

### Resource Limits

Add resource limits to the container in `deployment.yaml`:
```yaml
resources:
  requests:
    memory: "64Mi"
    cpu: "100m"
  limits:
    memory: "128Mi"
    cpu: "200m"
```

### Service Type

To expose the service externally, change the service type in `service.yaml`:
```yaml
spec:
  type: LoadBalancer  # or NodePort
```

## Troubleshooting

### Check Pod Status
```bash
kubectl describe pod -l app=dns-pihole-backend
```

### View Logs
```bash
kubectl logs -l app=dns-pihole-backend --tail=100
```

### Test Connectivity
```bash
kubectl exec -it deployment/dns-pihole-backend -- wget -O- http://localhost:7100/health
```

### Verify Pi-hole Connectivity
```bash
# Replace with your Pi-hole URL
kubectl exec -it deployment/dns-pihole-backend -- wget -O- http://pihole:80/admin/api.php?version
```
