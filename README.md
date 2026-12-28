# busboard

Busboard displays live arrivals and departures for BusMinder services at a collection point.

Busboard shows **Arrived** when fresh GPS reports place a vehicle within 10 m of the same spot inside the collection area for at least 5 seconds. GPS cannot confirm whether boarding has started.

```sh
mise install
cp config.example.yaml config.yaml
# Fill in your BusMinder group, collection point and expected trips.
mise run dev
```

Open [localhost:5173](http://localhost:5173). Set `BUSBOARD_CONFIG` to use another file. Busboard tracks continuously by default. Set `service_window` to pause the feed outside specified hours. `TZ` sets the time zone for that window and optional timetable entries. Boarding points and scheduled departure times are optional.

The display follows the browser's theme and time zone. Override either with `?theme=dark&timezone=Pacific%2FAuckland`.

Use `mise run build` to build the Go binary with the frontend embedded, or `mise run container-build` to build the image. Mount your configuration at `/config.yaml` in the container or set `BUSBOARD_CONFIG` to its mounted path. The server listens on port 8080 by default and streams board updates over SSE at `/api/board`.
