# Les binaires sont compilés sur le PC (build.ps1) : le Pi n'a rien à compiler.
FROM scratch
COPY dist/linux-arm64/ /app/
WORKDIR /app
USER 1000:1000
ENTRYPOINT ["/app/bambutv"]
