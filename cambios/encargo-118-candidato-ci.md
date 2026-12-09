# Candidato de integración

- Se prepara una mezcla con los SHA de la base y del PR en una rama temporal de GitHub y se vincula su CI a la cola en una transacción.
- Los checks usan el archivo de configuración del candidato y el SHA base registrado. El candidato no solicita despliegues ni fusiones automáticas.
- La preparación queda disponible para conectar con el trabajador de la cola en un cambio posterior.
