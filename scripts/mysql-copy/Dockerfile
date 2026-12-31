FROM python:3.12-slim
RUN pip install --no-cache-dir "psycopg[binary]==3.2.9" "PyMySQL[rsa]==1.1.2"
COPY copy_db.py /copy_db.py
ENTRYPOINT ["python", "-u", "/copy_db.py"]
