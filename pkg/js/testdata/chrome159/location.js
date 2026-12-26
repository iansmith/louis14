log(typeof location.origin + "," + location.origin + "," + location.protocol + "," + JSON.stringify(location.host) + "," + JSON.stringify(location.hostname) + "," + JSON.stringify(location.port) + "," + JSON.stringify(location.search) + "," + JSON.stringify(location.hash));
log(location.pathname === new URL(location.href).pathname);
log(String(location) === location.href);
log(self.location === location && window.location === document.location);
