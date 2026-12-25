(function() {
  var protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
  var wsUrl = protocol + '//' + location.host + '/wails/events';
  var ws = null;
  var retry = 1000;
  var connectedBefore = false;
  function dispatch(event) {
    try {
      if (window._wails && typeof window._wails.dispatchWailsEvent === 'function') {
        window._wails.dispatchWailsEvent(event);
      }
    } catch (err) {}
  }
  function schedule() {
    var delay = retry;
    retry = Math.min(retry * 2, 15000);
    setTimeout(connect, delay);
  }
  function connect() {
    try {
      ws = new WebSocket(wsUrl);
    } catch (err) {
      schedule();
      return;
    }
    ws.onopen = function() {
      retry = 1000;
      // Every reconnect (not the first connect) means events may have been
      // missed: dispatch the same env:resync the remote environment stream
      // emits. The active environment here is always the local engine.
      if (connectedBefore) {
        dispatch({ name: 'env:resync', data: { id: 'local' } });
      }
      connectedBefore = true;
    };
    ws.onmessage = function(e) {
      try { dispatch(JSON.parse(e.data)); } catch (err) {}
    };
    ws.onclose = function() { schedule(); };
    ws.onerror = function() { try { ws.close(); } catch (err) {} };
  }
  connect();
})();
