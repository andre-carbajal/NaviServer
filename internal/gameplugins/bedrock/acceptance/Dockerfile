# Optional acceptance environment ONLY. No BDS download, license acceptance or game binary.
FROM ubuntu:22.04
# GTK is required only by the compiled cmd/server test harness; BDS itself is downloaded by the opt-in test.
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates libcurl4 libssl3 libayatana-appindicator3-1 && rm -rf /var/lib/apt/lists/*
WORKDIR /acceptance
# Mount NaviServer, independently built adapter package and explicitly provisioned data.
CMD ["/bin/bash"]
