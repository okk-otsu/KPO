#!/usr/bin/env python3
"""Сквозная проверка запущенного Compose. Создаёт две учебные сдачи."""
import json
from pathlib import Path
import sys
import urllib.error
import urllib.request
import uuid

BASE = sys.argv[1] if len(sys.argv) > 1 else 'http://localhost:8080'
ROOT = Path(__file__).resolve().parents[1]
ASSIGNMENT = 'smoke-' + uuid.uuid4().hex[:8]


def call(method, path, body=None, headers=None, status=200):
    req = urllib.request.Request(BASE + path, data=body, headers=headers or {}, method=method)
    try:
        response = urllib.request.urlopen(req, timeout=110)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        data = response.read()
        assert response.status == status, (path, response.status, data)
        return data


def upload(filename):
    boundary = uuid.uuid4().hex
    body = bytearray()
    for key, value in [('student_id', 'smoke-student'), ('assignment_id', ASSIGNMENT)]:
        body.extend(f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"\r\n\r\n{value}\r\n'.encode())
    body.extend(f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{filename}"\r\nContent-Type: application/zip\r\n\r\n'.encode())
    original = (ROOT / 'docs/postman' / filename).read_bytes()
    body.extend(original)
    body.extend(f'\r\n--{boundary}--\r\n'.encode())
    result = json.loads(call('POST', '/submissions', body, {'Content-Type': 'multipart/form-data; boundary=' + boundary}, 201))
    sid = result['submission_id']
    assert call('GET', f'/submissions/{sid}/file') == original
    assert json.loads(call('GET', f'/submissions/{sid}'))['assignment_id'] == ASSIGNMENT
    assert json.loads(call('GET', f'/reports/{sid}')) == result['report']
    assert b'<html' in call('GET', f'/ui/reports/{sid}')
    return sid, result['report']['success']


call('GET', '/health')
passed, ok = upload('go-project.zip')
assert ok
failed, ok = upload('empty.txt')
assert not ok
retry = json.loads(call('POST', f'/submissions/{passed}/analyze'))
assert retry['success']
summary = json.loads(call('GET', f'/assignments/{ASSIGNMENT}/reports'))
assert (summary['total'], summary['passed'], summary['failed']) == (2, 1, 1), summary
assert b'<table>' in call('GET', '/ui/assignments?assignment_id=' + ASSIGNMENT)
call('GET', '/reports/does-not-exist', status=404)
call('POST', '/submissions', b'invalid', {'Content-Type': 'text/plain'}, status=400)
print('PASS: загрузка, скачивание, зелёный/красный отчёт, повтор, сводка, HTML, ошибки')
print('assignment_id=' + ASSIGNMENT)
