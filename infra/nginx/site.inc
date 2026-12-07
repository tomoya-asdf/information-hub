root /usr/share/nginx/html;
index index.html;
server_tokens off;
client_max_body_size 33m;
add_header X-Content-Type-Options nosniff always;
add_header X-Frame-Options DENY always;
add_header Referrer-Policy strict-origin-when-cross-origin always;
add_header Content-Security-Policy "default-src 'self'; base-uri 'self'; frame-ancestors 'none'; object-src 'none'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://tile.openstreetmap.org; connect-src 'self' https://tile.openstreetmap.org; worker-src 'self' blob:" always;

location /api/ {
    resolver 127.0.0.11 valid=10s;
    set $backend http://api:8080;
    proxy_pass $backend;
    proxy_http_version 1.1;
    proxy_set_header Host $http_host;
    proxy_set_header Connection "";
    proxy_read_timeout 75s;
    proxy_buffering off;
    proxy_cache off;
}

location = /mcp {
    resolver 127.0.0.11 valid=10s;
    set $backend http://api:8080;
    proxy_pass $backend;
    proxy_http_version 1.1;
    proxy_set_header Host $http_host;
    proxy_set_header Connection "";
    proxy_read_timeout 30s;
    proxy_buffering off;
    proxy_request_buffering off;
    proxy_cache off;
    client_max_body_size 1m;
}

location /_app/immutable/ {
    expires 365d;
    try_files $uri =404;
}

location / {
    try_files $uri $uri/ =404;
}
