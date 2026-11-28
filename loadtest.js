import http from 'k6/http';
import { check } from 'k6';

export const options = {
  vus: 200,
  duration: '15s',
};

export default function () {
  const payload = JSON.stringify({
    event_id: 1,
    user_id: `user-${__VU}`,
  });

  const params = {
    headers: {
      'Content-Type': 'application/json',
      'Idempotency-Key': `req-${__VU}-${__ITER}`,
    },
  };

  const res = http.post('http://localhost:8080/book', payload, params);

  check(res, {
    'valid status (200 booked or 409 sold out)': (r) => r.status === 200 || r.status === 409,
  });
}
