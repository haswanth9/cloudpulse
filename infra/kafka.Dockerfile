FROM apache/kafka:4.1.1
USER root
RUN install -d -o appuser -g appuser -m 0750 /var/lib/cloudpulse-kafka
USER appuser
